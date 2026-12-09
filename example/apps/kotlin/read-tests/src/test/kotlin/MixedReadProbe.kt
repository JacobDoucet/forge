import kotlinx.coroutines.runBlocking

fun main(args: Array<String>) = runBlocking {
    checkReadClients(args.single())
    println("Mixed Kotlin clients passed over HTTP")
}
